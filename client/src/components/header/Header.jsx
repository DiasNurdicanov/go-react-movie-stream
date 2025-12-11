import { useState } from "react"
import Button from "react-bootstrap/Button"
import Container from "react-bootstrap/Container"
import Nav from "react-bootstrap/Nav"
import NavBar from "react-bootstrap/Navbar"
import { useNavigate, NavLink, Link } from "react-router-dom"
import useAuth from '../../hooks/useAuth'

const Header = ({ handleLogout }) => {
  const navigate = useNavigate()
  const { auth } = useAuth()

  return (
    <NavBar bg="dark" variant="dark" expand="lg" sticky="top" className="shadow-sm">
      <Container>
        <NavBar.Brand>
          Magic stream
        </NavBar.Brand>

        <NavBar.Toggle aria-controls="main-navbar-nav" />
        <NavBar.Collapse>
          <Nav className="me-auto">
            <Nav.Link as={NavLink} to="/">Home</Nav.Link>
            <Nav.Link as={NavLink} to="/recommended">Recommended</Nav.Link>
          </Nav>

          <Nav className="ms-auto align-items-cemter">
            {auth ? (
              <>
                <span className="me-3 text-light">
                  Hello, <strong>{auth.first_name}</strong>
                </span>
                <Button variant="outline-light" size="sm" onClick={handleLogout}>Logout</Button>
              </>
            ) : (
              <>
                <Button
                  variant="outline-info"
                  size="sm"
                  className="me-2"
                  onClick={() => navigate("/login")}
                >
                  Login
                </Button>
                <Button
                  variant="info"
                  size="sm"
                  onClick={() => navigate("/register")}
                >
                  Register
                </Button>
              </>
            )}

          </Nav>
        </NavBar.Collapse>
      </Container>
    </NavBar>
  )
}
export default Header